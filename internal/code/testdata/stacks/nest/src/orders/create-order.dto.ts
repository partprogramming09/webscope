import { IsOptional, IsString } from 'class-validator';

export class CreateOrderDto {
  @IsString()
  customer_id: string;

  @IsString()
  status: string;

  @IsOptional()
  @IsString()
  notes?: string;
}
